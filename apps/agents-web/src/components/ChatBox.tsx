import { useState, type FormEvent, type KeyboardEvent } from "react";
import type { Schema } from "@/api/client";

interface Props {
  // message is the schema of the agent's "message" field.
  message: Schema;
  running: boolean;
  onSend: (text: string) => void;
  onStop: () => void;
}

// ChatBox is where staff type to an agent that takes a message. Enter
// sends; Shift+Enter starts a new line.
export function ChatBox({ message, running, onSend, onStop }: Props) {
  const [text, setText] = useState("");

  const send = (e?: FormEvent) => {
    e?.preventDefault();
    if (running || !text.trim()) return;
    onSend(text.trim());
    setText("");
  };

  const onKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) send(e);
  };

  return (
    <form className="chatbox" onSubmit={send}>
      <label>
        <span className="visually-hidden">Message</span>
        <textarea
          rows={3}
          value={text}
          maxLength={message.maxLength}
          placeholder={message.description ?? "Write a message"}
          onChange={(e) => setText(e.target.value)}
          onKeyDown={onKeyDown}
        />
      </label>
      {running ? (
        <button type="button" onClick={onStop}>
          Stop
        </button>
      ) : (
        <button type="submit" disabled={!text.trim()}>
          Send
        </button>
      )}
    </form>
  );
}
