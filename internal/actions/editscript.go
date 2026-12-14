package actions

type EditScript struct {
	actions []Action
}

func NewEditScript() *EditScript {
	return &EditScript{}
}

func (es *EditScript) Add(a Action) {
	es.actions = append(es.actions, a)
}

func (es *EditScript) Size() int {
	return len(es.actions)
}

func (es *EditScript) Actions() []Action {
	return es.actions
}
