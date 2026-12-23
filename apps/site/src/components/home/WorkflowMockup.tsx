import { home } from "@/content/home";
import { statusLabel } from "@/content/site";

// The hero's illustrative interface: one workflow run with a status per step.
// Status is written out, never shown by colour alone.
export function WorkflowMockup() {
  const { caption, title, record, steps } = home.mockup;
  return (
    <figure className="mockup" aria-labelledby="mockup-caption">
      <div className="mockup-card">
        <div className="mockup-head">
          <span className="mockup-title">{title}</span>
          <code className="mockup-record">{record}</code>
        </div>
        <ol className="mockup-steps">
          {steps.map((step) => (
            <li key={step.label} className="mockup-step" data-status={step.status}>
              <span className="mockup-dot" aria-hidden="true" />
              <span className="mockup-label">{step.label}</span>
              {step.time ? <time className="mockup-time">{step.time}</time> : null}
              <span className={`status status-${step.status}`}>{statusLabel[step.status]}</span>
            </li>
          ))}
        </ol>
      </div>
      <figcaption className="mockup-caption" id="mockup-caption">
        {caption}
      </figcaption>
    </figure>
  );
}
