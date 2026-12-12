package cache

type LRUCache interface {
	Add(key, value string) bool
	Get(key string) (value string, ok bool)
	Remove(key string) (ok bool)
}

type lruNode struct {
	key   string
	value string
	prev  *lruNode
	next  *lruNode
}

type lruCache struct {
	capacity int
	items    map[string]*lruNode
	//head - недавно использованный/самый приоритетный
	//tail - давно не использованный/наименее приоритетный
	head *lruNode
	tail *lruNode
}

var _ LRUCache = (*lruCache)(nil)

func NewLRUCache(n int) LRUCache {
	if n < 0 {
		n = 0
	}

	return &lruCache{
		capacity: n,
		items:    make(map[string]*lruNode),
	}
}

func (c *lruCache) Add(key, value string) bool {
	if c.capacity <= 0 {
		return false
	}

	if _, exists := c.items[key]; exists {
		return false
	}

	node := &lruNode{
		key:   key,
		value: value,
	}

	c.items[key] = node
	c.pushFront(node)

	if len(c.items) > c.capacity {
		c.evictTail()
	}

	return true
}

func (c *lruCache) Get(key string) (string, bool) {
	node, ok := c.items[key]
	if !ok {
		return "", false
	}

	c.moveToFront(node)

	return node.value, true
}

func (c *lruCache) Remove(key string) bool {
	node, ok := c.items[key]
	if !ok {
		return false
	}

	c.unlink(node)
	delete(c.items, key)

	return true
}

func (c *lruCache) pushFront(node *lruNode) {
	node.prev = nil
	node.next = c.head

	if c.head != nil {
		c.head.prev = node
	}

	c.head = node
	if c.tail == nil {
		c.tail = node
	}
}

func (c *lruCache) moveToFront(node *lruNode) {
	if c.head == node {
		return
	}

	c.unlink(node)
	c.pushFront(node)
}

func (c *lruCache) unlink(node *lruNode) {
	prev, next := node.prev, node.next
	if node.prev != nil {
		next.prev = node.next
	} else {
		c.head = node.next
	}

	if node.next != nil {
		node.next.prev = node.prev
	} else {
		c.tail = node.prev
	}

	node.prev = nil
	node.next = nil
}

func (c *lruCache) evictTail() {
	if c.tail == nil {
		return
	}

	tail := c.tail
	c.unlink(tail)
	delete(c.items, tail.key)
}
