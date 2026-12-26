import type { RouteObject } from "react-router";
import { Layout } from "./components/Layout";
import { ConsultationPage } from "./pages/ConsultationPage";
import { HomePage } from "./pages/HomePage";
import { NotFoundPage } from "./pages/NotFoundPage";
import { ServicesPage } from "./pages/ServicesPage";

// Every route but "*" is a public page and needs its entry in content/pages.ts,
// which gives it its title, its ready-made HTML and its place in the sitemap
// (pages.test.ts fails without one).
export const routes: RouteObject[] = [
  {
    path: "/",
    element: <Layout />,
    children: [
      { index: true, element: <HomePage /> },
      { path: "services", element: <ServicesPage /> },
      { path: "consultation", element: <ConsultationPage /> },
      { path: "*", element: <NotFoundPage /> },
    ],
  },
];
