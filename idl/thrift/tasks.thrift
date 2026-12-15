namespace go tasks

// Async task reads on /api/v1. Connection tests and other admin-triggered jobs
// return a task id; the client polls this endpoint until a terminal state.

struct TaskProgress {
  1: i64 completed
  2: i64 total
  3: string unit
}

struct TaskError {
  1: string type
  2: string title
  3: i32 status
  4: string detail
  5: string request_id
}

struct Task {
  1: i64 id
  2: string kind
  3: string state
  4: TaskProgress progress
  5: optional TaskError error
  6: string created_at
  7: string updated_at
}

struct GetTaskRequest {
  1: i64 task_id (api.path="task_id")
}

service TaskService {
  Task GetTask(1: GetTaskRequest req) (api.get="/api/v1/tasks/:task_id")
}
