package git

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
)

type ProgressCallback func(current, total int)

type Repository struct {
	Path   string
	Status *Status
	Parent *Repository
}

type Walker struct {
	root           string
	parallel       int
	repos          []*Repository
	progressCb     ProgressCallback
	estimatedTotal int
}

type walkJob struct {
	dir    string
	parent *Repository
	depth  int
}

func NewWalker(root string) *Walker {
	return &Walker{root: root, parallel: 8}
}

func (w *Walker) SetParallel(n int) {
	if n < 1 {
		n = 1
	}
	w.parallel = n
}

func (w *Walker) SetProgressCallback(cb ProgressCallback) {
	w.progressCb = cb
}

func (w *Walker) Walk(ctx context.Context) ([]*Repository, error) {
	w.repos = make([]*Repository, 0)

	absRoot, err := filepath.Abs(w.root)
	if err != nil {
		return nil, err
	}

	w.estimateTopLevelDirs(absRoot)

	var mu sync.Mutex
	visited := make(map[string]bool)
	current := 0

	// pending counts jobs currently in the queue or being processed.
	// It reaches 0 exactly when all work is done; the worker that observes
	// 0 closes the queue (CAS guarantees a single close).
	queue := make(chan walkJob, 256)
	var pending int64 = 1
	var closed int32
	queue <- walkJob{dir: absRoot, depth: 0}

	enqueue := func(j walkJob) {
		atomic.AddInt64(&pending, 1)
		queue <- j
	}

	var firstErr error
	workersDone := make(chan struct{}, w.parallel)

	for i := 0; i < w.parallel; i++ {
		go func() {
			defer func() { workersDone <- struct{}{} }()
			for {
				select {
				case <-ctx.Done():
					return
				case j, ok := <-queue:
					if !ok {
						return
					}
					// Children are enqueued inside processDir before this
					// decrement, so pending can only reach 0 when the queue
					// is empty and no worker is still processing.
					if err := w.processDir(ctx, j, &mu, visited, &current, enqueue); err != nil {
						mu.Lock()
						if firstErr == nil {
							firstErr = err
						}
						mu.Unlock()
					}
					if atomic.AddInt64(&pending, -1) == 0 {
						if atomic.CompareAndSwapInt32(&closed, 0, 1) {
							close(queue)
						}
					}
				}
			}
		}()
	}

	for i := 0; i < w.parallel; i++ {
		<-workersDone
	}

	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if firstErr != nil {
		return nil, firstErr
	}

	return w.repos, nil
}

func (w *Walker) processDir(ctx context.Context, j walkJob, mu *sync.Mutex, visited map[string]bool, current *int, enqueue func(walkJob)) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}

	if j.depth == 1 {
		mu.Lock()
		*current++
		cur, total := *current, w.estimatedTotal
		mu.Unlock()

		if w.progressCb != nil && total > 0 {
			w.progressCb(cur, total)
		}
	}

	entries, err := os.ReadDir(j.dir)
	if err != nil {
		if j.depth == 0 {
			return err
		}
		return nil
	}

	hasGit := false
	var gitDir string

	for _, entry := range entries {
		if entry.IsDir() && entry.Name() == ".git" {
			hasGit = true
			gitDir = filepath.Join(j.dir, ".git")
			break
		}
	}

	if hasGit {
		realGitDir, err := filepath.EvalSymlinks(gitDir)
		if err == nil {
			gitDir = realGitDir
		}

		mu.Lock()
		alreadyVisited := visited[gitDir]
		visited[gitDir] = true
		mu.Unlock()

		status, err := w.getRepoStatus(ctx, gitDir)
		if err != nil {
			return err
		}

		var parent = j.parent
		if !alreadyVisited {
			repo := &Repository{
				Path:   j.dir,
				Status: status,
				Parent: j.parent,
			}
			mu.Lock()
			w.repos = append(w.repos, repo)
			mu.Unlock()
			parent = repo
		}

		submodules, err := w.getSubmodules(ctx, j.dir)
		if err == nil && len(submodules) > 0 {
			for _, subPath := range submodules {
				subGitDir := filepath.Join(subPath, ".git")

				mu.Lock()
				skip := visited[subGitDir]
				visited[subGitDir] = true
				mu.Unlock()

				if skip {
					continue
				}

				subStatus, err := w.getRepoStatus(ctx, subGitDir)
				if err != nil {
					continue
				}
				subStatus.IsSubmodule = true

				mu.Lock()
				w.repos = append(w.repos, &Repository{
					Path:   subPath,
					Status: subStatus,
					Parent: parent,
				})
				mu.Unlock()
			}
		}

		return nil
	}

	for _, entry := range entries {
		if !entry.IsDir() || entry.Name() == ".git" {
			continue
		}

		enqueue(walkJob{
			dir:    filepath.Join(j.dir, entry.Name()),
			parent: j.parent,
			depth:  j.depth + 1,
		})
	}

	return nil
}

func (w *Walker) estimateTopLevelDirs(root string) {
	entries, err := os.ReadDir(root)
	if err != nil {
		w.estimatedTotal = 10
		return
	}

	count := 0
	for _, entry := range entries {
		if entry.IsDir() && entry.Name() != ".git" {
			count++
		}
	}

	if count == 0 {
		count = 10
	}

	w.estimatedTotal = count
}

func (w *Walker) getSubmodules(ctx context.Context, repoPath string) ([]string, error) {
	cmd := exec.CommandContext(ctx, "git", "submodule", "status")
	cmd.Dir = repoPath

	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	submodules := make([]string, 0)
	scanner := bufio.NewScanner(strings.NewReader(string(output)))
	for scanner.Scan() {
		line := scanner.Text()
		parts := strings.Fields(line)
		if len(parts) < 2 {
			continue
		}
		subPath := filepath.Join(repoPath, parts[1])
		submodules = append(submodules, subPath)
	}

	return submodules, nil
}

func (w *Walker) getRepoStatus(ctx context.Context, gitDir string) (*Status, error) {
	repoPath := filepath.Dir(gitDir)

	cmd := exec.CommandContext(ctx, "git", "status", "--porcelain=v2", "--branch")
	cmd.Dir = repoPath

	output, err := cmd.Output()
	if err != nil {
		return &Status{}, nil
	}

	status, err := ParsePorcelainV2(strings.NewReader(string(output)))
	if err != nil {
		return nil, err
	}

	return status, nil
}
