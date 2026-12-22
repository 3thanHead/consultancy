import { Link } from "react-router";
import { logo } from "@/brand/assets";

export function NotFoundPage() {
  return (
    <section className="centered">
      <img className="lockup-stacked" src={logo.stackedNavy} alt="" width="200" height="103" />
      <h1>Page not found</h1>
      <Link to="/" className="button-primary">
        Go home
      </Link>
    </section>
  );
}
