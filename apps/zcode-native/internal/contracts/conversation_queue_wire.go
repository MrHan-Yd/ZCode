package contracts

// queueWire/queueStateOf 从 projection 主文件抽出，保持单文件规模可控。

type queueWire struct {
	Items []struct {
		QueueItemID     string `json:"queueItemId"`
		SourceCommandID string `json:"sourceCommandId"`
		Text            string `json:"text"`
		Kind            string `json:"kind"`
		Delivery        struct {
			Admitted string `json:"admitted"`
		} `json:"delivery"`
		Order struct {
			AdmissionSeq int64 `json:"admissionSeq"`
		} `json:"order"`
		Dispatch struct {
			State string `json:"state"`
		} `json:"dispatch"`
	} `json:"items"`
	AutoDrain bool `json:"autoDrain"`
}

func queueStateOf(wire queueWire) QueueState {
	state := QueueState{AutoDrain: wire.AutoDrain, Items: make([]QueueItem, 0, len(wire.Items))}
	for _, item := range wire.Items {
		state.Items = append(state.Items, QueueItem{
			QueueItemID:     item.QueueItemID,
			SourceCommandID: item.SourceCommandID,
			Text:            item.Text,
			Kind:            item.Kind,
			Delivery:        Delivery(item.Delivery.Admitted),
			AdmissionSeq:    item.Order.AdmissionSeq,
			DispatchState:   QueueDispatchState(item.Dispatch.State),
		})
	}
	return state
}
