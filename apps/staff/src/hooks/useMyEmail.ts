import { useOutletContext } from "react-router";

// useMyEmail returns the signed-in staff member's email, in a page of Layout.
export const useMyEmail = () => useOutletContext<string>();
