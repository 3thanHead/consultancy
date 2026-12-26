import { StrictMode } from "react";
import { createRoot, hydrateRoot } from "react-dom/client";
import { createBrowserRouter, RouterProvider } from "react-router";
import { routes } from "./routes";
import "@fontsource/poppins/latin-700.css";
import "./tokens.css";
import "./index.css";

const root = document.getElementById("root")!;
const app = (
  <StrictMode>
    <RouterProvider router={createBrowserRouter(routes)} />
  </StrictMode>
);

// A production build's pages arrive as ready-made HTML (prerender.ts), which
// React takes over. The dev server's index.html is empty.
if (root.hasChildNodes()) hydrateRoot(root, app);
else createRoot(root).render(app);
