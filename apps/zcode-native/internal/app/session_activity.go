package app

import "sort"

// SessionActivity 是设置平台副作用消费的只读执行投影，不建立运行状态 owner。
type SessionActivity struct {
	SessionID string
	LogEpoch  string
	Revision  int64
	Running   bool
}

func (c *SessionCommandController) SessionActivities() []SessionActivity {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil
	}
	result := make([]SessionActivity, 0, len(c.projections))
	for id, projection := range c.projections {
		result = append(result, SessionActivity{SessionID: id, LogEpoch: projection.State.LogEpoch, Revision: projection.State.Revision, Running: len(projection.ActiveWorks) > 0})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].SessionID < result[j].SessionID })
	return result
}
