import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// L'API tourne sur le meme port en production (binaire Go qui sert web/dist).
// En developpement, le proxy evite toute configuration CORS.
export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    proxy: {
      "/api": { target: "http://localhost:8080", changeOrigin: true },
    },
  },
});
