import { createBrowserRouter } from "react-router";
import { Layout } from "./components/Layout";
import { ConsultationPage } from "./pages/ConsultationPage";
import { HomePage } from "./pages/HomePage";
import { NotFoundPage } from "./pages/NotFoundPage";
import { ServicesPage } from "./pages/ServicesPage";

export const router = createBrowserRouter([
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
]);
