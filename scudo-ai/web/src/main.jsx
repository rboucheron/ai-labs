import { render } from "preact"
import { useEffect, useRef, useState } from "preact/hooks"
import "./style.css"

const suggestions = [
  "Explore this workspace",
  "Explain the project architecture",
  "Find potential bugs",
  "Write tests for this code",
]

async function request(path, options = {}) {
  const response = await fetch(path, {
    ...options,
    headers: { "Content-Type": "application/json", ...(options.headers || {}) },
  })
  const payload = await response.json().catch(() => ({}))
  if (!response.ok) throw new Error(payload.error || "The request failed.")
  return payload
}

function App() {
  const [status, setStatus] = useState(null)
  const [messages, setMessages] = useState([])
  const [draft, setDraft] = useState("")
  const [busy, setBusy] = useState(false)
  const [pending, setPending] = useState(null)
  const [error, setError] = useState("")
  const [used, setUsed] = useState(false)
  const listRef = useRef(null)
  const textareaRef = useRef(null)

  useEffect(() => {
    request("/api/status").then(setStatus).catch((err) => setError(err.message))
  }, [])

  useEffect(() => {
    listRef.current?.scrollTo({ top: listRef.current.scrollHeight, behavior: "smooth" })
  }, [messages, busy, pending])

  async function sendMessage(value) {
    const message = value.trim()
    if (!message || busy) return
    setDraft("")
    setError("")
    setUsed(true)
    setMessages((items) => [...items, { role: "user", content: message }])
    setBusy(true)

    let finished = false
    const chat = request("/api/chat", { method: "POST", body: JSON.stringify({ message }) })
    chat.finally(() => { finished = true }).catch(() => {})

    try {
      while (!finished) {
        try {
          const approval = await request("/api/approval")
          if (approval.pending) setPending(approval.action)
        } catch (_err) {}
        await new Promise((resolve) => setTimeout(resolve, 450))
      }
      const result = await chat
      setMessages((items) => [...items, { role: "assistant", content: result.answer || "" }])
    } catch (err) {
      setError(err.message)
      setMessages((items) => [...items, { role: "assistant", content: err.message, error: true }])
    } finally {
      setPending(null)
      setBusy(false)
      textareaRef.current?.focus()
    }
  }

  async function decide(approved) {
    try {
      await request("/api/approval", { method: "POST", body: JSON.stringify({ approved }) })
      setPending(null)
    } catch (err) {
      setError(err.message)
    }
  }

  async function resetChat() {
    if (busy) return
    try {
      await request("/api/reset", { method: "POST", body: "{}" })
      setMessages([])
      setError("")
      setUsed(false)
    } catch (err) {
      setError(err.message)
    }
  }

  function onSubmit(event) {
    event.preventDefault()
    void sendMessage(draft)
  }

  function onKeyDown(event) {
    if (event.key === "Enter" && !event.shiftKey) {
      event.preventDefault()
      void sendMessage(draft)
    }
  }

  const model = status?.model || "Connecting…"

  return (
    <div class="shell">
      <header class="topbar">
        <a class="brand" href="/" aria-label="scudo-ai home">
          <span class="brand-mark">Q</span>
          <span>scudo-ai</span>
        </a>
        <div class="topbar-right">
          <span class={"connection-dot " + (status?.ollama_available ? "online" : "offline")}></span>
          <span class="model-name">{model}</span>
          <button class="icon-button" onClick={resetChat} disabled={busy} title="New conversation" aria-label="New conversation">↺</button>
        </div>
      </header>

      <main class="conversation">
        <div class="messages" ref={listRef} aria-live="polite">
          {!used && (
            <section class="welcome">
              <div class="welcome-mark">Q</div>
              <p class="eyebrow">YOUR LOCAL AI ASSISTANT</p>
              <h1>What are we working on?</h1>
              <p class="welcome-copy">Ask scudo-ai to understand your code, investigate an issue or make a change in your workspace.</p>
              <div class="suggestions">
                {suggestions.map((item) => (
                  <button class="suggestion" key={item} onClick={() => void sendMessage(item)} disabled={busy}>{item}<span>↗</span></button>
                ))}
              </div>
            </section>
          )}
          {messages.map((message, index) => (
            <article class={"message " + message.role} key={index}>
              {message.role === "assistant" && <div class="assistant-avatar">Q</div>}
              <div class={"message-content " + (message.error ? "message-error" : "")}>
                <div class="message-label">{message.role === "assistant" ? "scudo-ai" : "YOU"}</div>
                <div class="message-text">{message.content}</div>
                {message.role === "assistant" && !message.error && (
                  <button class="copy-button" onClick={() => navigator.clipboard?.writeText(message.content)}>Copy</button>
                )}
              </div>
            </article>
          ))}
          {busy && !pending && (
            <div class="thinking"><span class="assistant-avatar">Q</span><span class="thinking-dots"><i></i><i></i><i></i></span><span>scudo-ai is thinking</span></div>
          )}
          {pending && (
            <section class="approval">
              <div class="approval-heading"><span class="approval-icon">!</span><div><strong>Approval required</strong><p>scudo-ai wants to perform an action in your workspace.</p></div></div>
              <div class="approval-details">
                <div><span>Action</span><strong>{pending.summary}</strong></div>
                <div><span>Tool</span><strong>{pending.tool}</strong></div>
                <div><span>Risk</span><strong class={"risk-" + pending.risk}>{(pending.risk || "unknown").toUpperCase()}</strong></div>
                <div><span>Workspace</span><code>{pending.workspace}</code></div>
                {pending.target && <div><span>Target</span><code>{pending.target}</code></div>}
                {pending.command && <div class="approval-command"><span>Exact command</span><pre>{pending.command}</pre></div>}
                {pending.reason && <p class="approval-reason">{pending.reason}</p>}
                {pending.preview && <div class="approval-command"><span>Content preview</span><pre>{pending.preview}</pre></div>}
              </div>
              <div class="approval-actions">
                <button class="button button-quiet" onClick={() => void decide(false)}>Reject</button>
                <button class="button button-primary" onClick={() => void decide(true)}>Approve action</button>
              </div>
            </section>
          )}
        </div>

        <div class="composer-wrap">
          {error && <p class="error-banner">{error}</p>}
          {status && !status.ollama_available && <p class="error-banner">Ollama is not reachable. Start it with <code>ollama serve</code>.</p>}
          <form class="composer" onSubmit={onSubmit}>
            <textarea
              ref={textareaRef}
              value={draft}
              onInput={(event) => setDraft(event.currentTarget.value)}
              onKeyDown={onKeyDown}
              placeholder="Message scudo-ai…"
              rows="1"
              maxLength="4000"
              disabled={busy}
              aria-label="Message scudo-ai"
            />
            <div class="composer-footer">
              <span class="composer-hint">Enter to send · Shift + Enter for a new line</span>
              <button class="send-button" type="submit" disabled={busy || !draft.trim()} aria-label="Send message">{busy ? "…" : "↑"}</button>
            </div>
          </form>
          <p class="disclaimer">scudo-ai runs locally. File changes and shell commands always require your approval.</p>
        </div>
      </main>
      <footer class="footer"><span>LOCAL SESSION</span><span>{status?.workspace || "Workspace loading…"}</span></footer>
    </div>
  )
}

render(<App />, document.getElementById("app"))
