import { createBrowserRouter } from "react-router";
import { Layout } from "./components/Layout";
import { ConsultationPage } from "./pages/ConsultationPage";
import { HomePage } from "./pages/HomePage";
import { NotFoundPage } from "./pages/NotFoundPage";

export const router = createBrowserRouter([
  {
    path: "/",
    element: <Layout />,
    children: [
      { index: true, element: <HomePage /> },
      { path: "consultation", element: <ConsultationPage /> },
      { path: "*", element: <NotFoundPage /> },
    ],
  },
]);
