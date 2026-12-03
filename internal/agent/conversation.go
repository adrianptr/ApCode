package agent

// Role says who wrote a message.
type Role string

// The roles of a conversation.
const (
	User      Role = "user"
	Assistant Role = "assistant"
	Note      Role = "note" // Something that ApCode tells, such as an error.
	Tool      Role = "tool" // The use of a tool by the agent.
)

// The states of a tool block.
const (
	ToolRunning = iota
	ToolDone
	ToolFailed
)

// Message is one entry of a conversation.
type Message struct {
	Role Role   `json:"role"`
	Text string `json:"text"`
	// The next fields describe the block of a tool.
	Title string `json:"title,omitempty"`
	Call  int    `json:"call,omitempty"` // The number of the call, to update the block.
	State int    `json:"state,omitempty"`
}

// Conversation is the messages that were exchanged with an agent. An answer
// grows while it arrives, until it is closed.
type Conversation struct {
	messages []Message
	open     bool // Whether the last message is an answer still arriving.
	revision int
}

// Load replaces the conversation with messages that were kept.
func (c *Conversation) Load(messages []Message) {
	c.messages = append([]Message(nil), messages...)
	c.open = false
	c.revision++
}

// Messages returns the messages. The caller must not change them.
func (c *Conversation) Messages() []Message {
	return c.messages
}

// Revision changes every time the conversation does, so that what was drawn
// from it can be kept until then.
func (c *Conversation) Revision() int {
	return c.revision
}

// Add appends a message, and ends the answer that was arriving.
func (c *Conversation) Add(role Role, text string) {
	c.open = false
	c.messages = append(c.messages, Message{Role: role, Text: text})
	c.revision++
}

// Append adds text to the answer that is arriving, and starts one if there is
// none.
func (c *Conversation) Append(text string) {
	if !c.open {
		c.messages = append(c.messages, Message{Role: Assistant})
		c.open = true
	}
	c.messages[len(c.messages)-1].Text += text
	c.revision++
}

// Close ends the answer that was arriving.
func (c *Conversation) Close() {
	c.open = false
}

// Writing reports whether an answer is arriving.
func (c *Conversation) Writing() bool {
	return c.open
}

// Activity shows the use of a tool: it starts a block for a new call, and
// updates the one of a call that is known. The answer that was arriving ends,
// so that what the agent says next goes after the block.
func (c *Conversation) Activity(call int, title, text string, state int) {
	c.open = false
	for i := len(c.messages) - 1; i >= 0; i-- {
		m := &c.messages[i]
		if m.Role == Tool && m.Call == call {
			m.Title, m.Text, m.State = title, text, state
			c.revision++
			return
		}
	}
	c.messages = append(c.messages, Message{Role: Tool, Title: title, Text: text, Call: call, State: state})
	c.revision++
}
