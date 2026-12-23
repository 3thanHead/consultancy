import { useEffect } from "react";
import { WorkflowMockup } from "@/components/home/WorkflowMockup";
import { home } from "@/content/home";
import { CONTACT_EMAIL, consultation, contactMailto } from "@/content/site";

export function HomePage() {
  const { hero, automate, example, howItWorks, services, contact } = home;

  // Arriving at /#contact from another page: the browser looks for the anchor
  // before React has rendered it, so scroll to it once the page is here.
  useEffect(() => {
    const id = decodeURIComponent(window.location.hash.slice(1));
    if (id) document.getElementById(id)?.scrollIntoView();
  }, []);

  return (
    <div className="home">
      <section className="hero" aria-labelledby="hero-title">
        <div className="hero-copy">
          <h1 id="hero-title">{hero.title}</h1>
          <p className="hero-lead">{hero.lead}</p>
          <a className="button-primary" href={consultation.href}>
            {consultation.label}
          </a>
          <p className="muted">{hero.note}</p>
        </div>
        <WorkflowMockup />
      </section>

      <section className="section" id={automate.id} aria-labelledby={`${automate.id}-title`}>
        <h2 id={`${automate.id}-title`}>{automate.title}</h2>
        <p className="section-lead">{automate.lead}</p>
        <ul className="cards">
          {automate.items.map((item) => (
            <li key={item.title} className="card">
              <h3>{item.title}</h3>
              <p>{item.body}</p>
            </li>
          ))}
        </ul>
      </section>

      <section className="section" id={example.id} aria-labelledby={`${example.id}-title`}>
        <div className="section-head">
          <h2 id={`${example.id}-title`}>{example.title}</h2>
          <span className="tag">{example.tag}</span>
        </div>
        <ol className="flow">
          {example.steps.map((step) => (
            <li key={step.title} className="flow-step">
              <h3>{step.title}</h3>
              <p>{step.body}</p>
            </li>
          ))}
        </ol>
        <p className="muted">{example.note}</p>
      </section>

      <section className="section" id={howItWorks.id} aria-labelledby={`${howItWorks.id}-title`}>
        <h2 id={`${howItWorks.id}-title`}>{howItWorks.title}</h2>
        <ol className="steps">
          {howItWorks.steps.map((step) => (
            <li key={step.title} className="step">
              <h3>{step.title}</h3>
              <p>{step.body}</p>
            </li>
          ))}
        </ol>
        <div className="plans">
          {howItWorks.plans.map((plan) => (
            <div key={plan.title} className="card plan">
              <h3>{plan.title}</h3>
              <p>{plan.body}</p>
            </div>
          ))}
        </div>
      </section>

      <section className="section" id={services.id} aria-labelledby={`${services.id}-title`}>
        <h2 id={`${services.id}-title`}>{services.title}</h2>
        <p className="section-lead">{services.lead}</p>
        <ul className="service-list">
          {services.items.map((item) => (
            <li key={item.title}>
              <h3>{item.title}</h3>
              <p>{item.body}</p>
            </li>
          ))}
        </ul>
      </section>

      <section
        className="section contact on-dark"
        id={contact.id}
        aria-labelledby={`${contact.id}-title`}
      >
        <h2 id={`${contact.id}-title`}>{contact.title}</h2>
        <p>{contact.lead}</p>
        <a className="button-primary" href={contactMailto}>
          {contact.action}
        </a>
        <p className="contact-note">
          {contact.emailNote} <a href={`mailto:${CONTACT_EMAIL}`}>{CONTACT_EMAIL}</a>.
        </p>
      </section>
    </div>
  );
}
