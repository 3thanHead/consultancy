import { useEffect, useState } from "react";
import { getStatus } from "@/api/client";

type ApiState = "checking" | "online" | "offline";

export function HomePage() {
  const [api, setApi] = useState<ApiState>("checking");

  useEffect(() => {
    getStatus()
      .then(() => setApi("online"))
      .catch(() => setApi("offline"));
  }, []);

  return (
    <section>
      <h1>Consulting, automated.</h1>
      <p>Find leads, book appointments and sign contracts in one place.</p>
      <p className="muted">API status: {api}</p>
    </section>
  );
}
