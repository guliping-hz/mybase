package events

import (
	"container/list"
	"reflect"
	"sync"
)

type EventData any
type Handler func(EventData)

func (h Handler) Address() int64 {
	if h == nil {
		return 0
	}
	return int64(reflect.ValueOf(h).Pointer())
}

//type HandlerOnce struct {
//	handler Handler
//	once    bool //true 表示只监听一次
//}

//type Handlers list.List //HandlerOnce

type PosElement struct {
	pos *list.Element
	evt string
}

type listenerEntry struct {
	fnAddr  int64
	handler Handler
	key     string
	target  string
	once    bool
}

type EventEmitters struct {
	mutex sync.Mutex

	dictHandlers map[string]*list.List
	dictTargets  map[string]map[int64][]*PosElement

	catch func()
}

func (e *EventEmitters) SetCatch(catch func()) {
	e.catch = catch
}

func (e *EventEmitters) safeDo(handler Handler, data EventData) {
	if e.catch != nil {
		defer e.catch()
	}
	if handler != nil {
		handler(data)
	}
}

func (e *EventEmitters) Emit(key string, data EventData) {
	e.mutex.Lock()
	defer e.mutex.Unlock()

	handlers, ok := e.dictHandlers[key]
	if !ok {
		return
	}
	for p := handlers.Front(); p != nil; {
		next := p.Next()
		entry := p.Value.(*listenerEntry)
		if entry.once {
			handlers.Remove(p)
			if handlerMap, ok := e.dictTargets[entry.target]; ok {
				if elements, ok := handlerMap[entry.fnAddr]; ok {
					remaining := elements[:0]
					for _, el := range elements {
						if el.pos != p {
							remaining = append(remaining, el)
						}
					}
					if len(remaining) == 0 {
						delete(handlerMap, entry.fnAddr)
						if len(handlerMap) == 0 {
							delete(e.dictTargets, entry.target)
						}
					} else {
						handlerMap[entry.fnAddr] = remaining
					}
				}
			}
		}
		go e.safeDo(entry.handler, data)
		p = next
	}
}

func (e *EventEmitters) Once(key string, handler Handler, target string) bool {
	return e.addListener(key, handler, target, true)
}

func (e *EventEmitters) Off(key string, handler Handler, target string) {
	if key == "" || handler == nil {
		return
	}
	e.off(key, handler.Address(), target)
}

func (e *EventEmitters) OffByTarget(target string) {
	e.off("", 0, target)
}

/*
*
session = 0 表示清空
*/
func (e *EventEmitters) off(key string, session int64, target string) {
	e.mutex.Lock()
	defer e.mutex.Unlock()

	handlerMap, ok := e.dictTargets[target]
	if !ok {
		return
	}

	if key != "" {
		handlers, ok := e.dictHandlers[key]
		if !ok {
			return
		}

		if session == 0 {
			panic("please check the code; must not do this")
		}

		if elements, ok := handlerMap[session]; ok {
			remaining := make([]*PosElement, 0, len(elements))
			for _, el := range elements {
				if el.evt == key {
					handlers.Remove(el.pos)
				} else {
					remaining = append(remaining, el)
				}
			}
			if len(remaining) == 0 {
				delete(handlerMap, session)
				if len(handlerMap) == 0 {
					delete(e.dictTargets, target)
				}
			} else {
				handlerMap[session] = remaining
			}
		}
		return
	}

	for k := range handlerMap {
		elements := handlerMap[k]
		for i := range elements {
			handlers, ok := e.dictHandlers[elements[i].evt]
			if !ok {
				continue
			}
			handlers.Remove(elements[i].pos)
		}

	}
	delete(e.dictTargets, target)
}

func (e *EventEmitters) On(key string, handler Handler, target string) bool {
	return e.addListener(key, handler, target, false)
}

func (e *EventEmitters) addListener(key string, handler Handler, target string, once bool) bool {
	if key == "" || handler == nil {
		return false
	}

	e.mutex.Lock()
	defer e.mutex.Unlock()

	if e.dictHandlers == nil {
		//初始化创建
		e.dictHandlers = make(map[string]*list.List)
		e.dictTargets = make(map[string]map[int64][]*PosElement)
	}

	handlers, ok := e.dictHandlers[key]
	if !ok {
		//创建列表
		handlers = &list.List{}
		e.dictHandlers[key] = handlers
	}

	hAddress := handler.Address()
	pos := handlers.PushBack(&listenerEntry{
		fnAddr:  hAddress,
		handler: handler,
		key:     key,
		target:  target,
		once:    once,
	})
	handlerMap, ok := e.dictTargets[target]
	if !ok {
		//创建字典
		handlerMap = make(map[int64][]*PosElement)
		e.dictTargets[target] = handlerMap
	}
	//这里改成列表，是因为可能多个key共享一个handler。
	handlerMap[hAddress] = append(handlerMap[hAddress], &PosElement{pos, key})
	return true
}

func (e *EventEmitters) Clear() {
	e.mutex.Lock()
	defer e.mutex.Unlock()

	e.dictHandlers = nil
	e.dictTargets = nil
}

var defaultEE = &EventEmitters{}

func Default() *EventEmitters {
	return defaultEE
}

func NewEventEmitters() *EventEmitters {
	return &EventEmitters{}
}
