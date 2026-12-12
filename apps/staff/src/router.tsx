import { createBrowserRouter, Navigate, type RouteObject } from "react-router";
import { Layout } from "./components/Layout";
import { LeadPage } from "./pages/leads/LeadPage";
import { LeadsPage } from "./pages/leads/LeadsPage";
import { NotFoundPage } from "./pages/NotFoundPage";

export const routes: RouteObject[] = [
  {
    path: "/",
    element: <Layout />,
    children: [
      { index: true, element: <Navigate to="/leads" replace /> },
      {
        path: "leads",
        children: [
          { index: true, element: <LeadsPage /> },
          { path: ":id", element: <LeadPage /> },
        ],
      },
      { path: "*", element: <NotFoundPage /> },
    ],
  },
];

export const createRouter = () => createBrowserRouter(routes);
