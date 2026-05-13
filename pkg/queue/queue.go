package queue

import (
	"context"
	"fmt"
	"sync"
	"time"

	"crypto/rand"
)

type Priority int

const (
	P0 Priority = iota
	P1
	P2
)

func (p Priority) String() string {
	switch p {
	case P0:
		return "P0"
	case P1:
		return "P1"
	case P2:
		return "P2"
	default:
		return "P?"
	}
}

type TaskStatus string

const (
	StatusPending   TaskStatus = "pending"
	StatusRunning   TaskStatus = "running"
	StatusCompleted TaskStatus = "completed"
	StatusFailed    TaskStatus = "failed"
)

type TaskResult struct {
	Output   string
	Provider string
	Model    string
	Usage    TokenUsage
	Duration time.Duration
	Error    error
}

type TokenUsage struct {
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
}

type TaskHandler func(ctx context.Context, task *Task) (*TaskResult, error)

type Task struct {
	ID        string
	Prompt    string
	Priority  Priority
	Provider  string
	CreatedAt time.Time
	Status    TaskStatus
	Result    *TaskResult
}

func NewTask(prompt string, priority Priority, provider string) *Task {
	return &Task{
		ID:        uuid(),
		Prompt:    prompt,
		Priority:  priority,
		Provider:  provider,
		CreatedAt: time.Now(),
		Status:    StatusPending,
	}
}

type Queue struct {
	tasks   []*Task
	mu      sync.Mutex
	handler TaskHandler
	workers int
}

func New(workers int, handler TaskHandler) *Queue {
	return &Queue{
		tasks:   make([]*Task, 0),
		handler: handler,
		workers: workers,
	}
}

func (q *Queue) Enqueue(task *Task) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.tasks = append(q.tasks, task)
}

func (q *Queue) EnqueueAndRun(task *Task) error {
	q.Enqueue(task)
	return q.processNext(task.ID)
}

func (q *Queue) processNext(taskID string) error {
	q.mu.Lock()
	idx := -1
	for i, t := range q.tasks {
		if t.ID == taskID {
			idx = i
			break
		}
	}
	if idx == -1 {
		q.mu.Unlock()
		return fmt.Errorf("task %s not found", taskID)
	}
	q.mu.Unlock()
	return nil
}

func (q *Queue) Next() *Task {
	q.mu.Lock()
	defer q.mu.Unlock()

	if len(q.tasks) == 0 {
		return nil
	}

	bestIdx := 0
	for i := 1; i < len(q.tasks); i++ {
		if q.tasks[i].Priority < q.tasks[bestIdx].Priority {
			bestIdx = i
		} else if q.tasks[i].Priority == q.tasks[bestIdx].Priority &&
			q.tasks[i].CreatedAt.Before(q.tasks[bestIdx].CreatedAt) {
			bestIdx = i
		}
	}

	task := q.tasks[bestIdx]
	q.tasks = append(q.tasks[:bestIdx], q.tasks[bestIdx+1:]...)
	return task
}

func (q *Queue) List() []*Task {
	q.mu.Lock()
	defer q.mu.Unlock()
	result := make([]*Task, len(q.tasks))
	copy(result, q.tasks)
	return result
}

func (q *Queue) Len() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.tasks)
}

type WorkerPool struct {
	queue   *Queue
	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	mu      sync.Mutex
	running bool
}

func NewWorkerPool(queue *Queue) *WorkerPool {
	return &WorkerPool{
		queue: queue,
	}
}

func (wp *WorkerPool) Start(count int) {
	wp.mu.Lock()
	if wp.running {
		wp.mu.Unlock()
		return
	}
	wp.ctx, wp.cancel = context.WithCancel(context.Background())
	wp.running = true
	wp.mu.Unlock()

	for i := 0; i < count; i++ {
		wp.wg.Add(1)
		go wp.worker(i)
	}
}

func (wp *WorkerPool) Stop() {
	wp.mu.Lock()
	if !wp.running {
		wp.mu.Unlock()
		return
	}
	wp.cancel()
	wp.running = false
	wp.mu.Unlock()
	wp.wg.Wait()
}

func (wp *WorkerPool) IsRunning() bool {
	wp.mu.Lock()
	defer wp.mu.Unlock()
	return wp.running
}

func (wp *WorkerPool) worker(id int) {
	defer wp.wg.Done()
	for {
		select {
		case <-wp.ctx.Done():
			return
		default:
			task := wp.queue.Next()
			if task == nil {
				time.Sleep(500 * time.Millisecond)
				continue
			}

			task.Status = StatusRunning
			ctx, cancel := context.WithTimeout(wp.ctx, 5*time.Minute)
			start := time.Now()
			result, err := wp.queue.handler(ctx, task)
			cancel()

			task.Result = result
			if err != nil {
				task.Status = StatusFailed
				task.Result = &TaskResult{Error: err, Duration: time.Since(start)}
			} else {
				task.Status = StatusCompleted
				task.Result.Duration = time.Since(start)
			}
		}
	}
}

func uuid() string {
	b := make([]byte, 8)
	rand.Read(b)
	return fmt.Sprintf("%x-%x", b[:4], b[4:])
}
