import { Link } from "react-router";
import { useScrollToHash } from "@/hooks/useScrollToHash";
import { services, servicesPage } from "@/content/services";
import { CONTACT_EMAIL, consultation } from "@/content/site";
import { home } from "@/content/home";

export function ServicesPage() {
  const { title, lead, fit, signsTitle, engagementTitle, closing } = servicesPage;
  useScrollToHash();

  return (
    <div className="services-page">
      <div className="page-intro">
        <h1>{title}</h1>
        <p className="section-lead">{lead}</p>
        <ul className="service-index" aria-label="Services on this page">
          {services.map((s) => (
            <li key={s.id}>
              <a href={`#${s.id}`}>{s.title}</a>
            </li>
          ))}
        </ul>
      </div>

      <section className="section fit" aria-labelledby="fit-title">
        <h2 id="fit-title">{fit.title}</h2>
        <p>{fit.body}</p>
        <p className="muted">{fit.notFit}</p>
      </section>

      {services.map((s) => (
        <section key={s.id} className="section service" id={s.id} aria-labelledby={`${s.id}-title`}>
          <h2 id={`${s.id}-title`}>{s.title}</h2>
          <p className="service-description">{s.description}</p>
          <div className="service-detail">
            <div>
              <h3>{signsTitle}</h3>
              <ul className="signs">
                {s.signs.map((sign) => (
                  <li key={sign}>{sign}</li>
                ))}
              </ul>
            </div>
            <div className="card">
              <h3>{engagementTitle}</h3>
              <p>{s.engagement}</p>
            </div>
          </div>
          <Link className="button-primary" to={consultation.href}>
            {consultation.label}
          </Link>
        </section>
      ))}

      <section className="section contact on-dark" aria-labelledby="closing-title">
        <h2 id="closing-title">{closing.title}</h2>
        <p>{closing.body}</p>
        <Link className="button-primary" to={consultation.href}>
          {consultation.label}
        </Link>
        <p className="contact-note">
          {home.contact.emailNote} <a href={`mailto:${CONTACT_EMAIL}`}>{CONTACT_EMAIL}</a>.
        </p>
      </section>
    </div>
  );
}
