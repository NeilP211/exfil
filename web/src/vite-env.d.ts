/// <reference types="vite/client" />

interface ImportMetaEnv {
  readonly VITE_EXFIL_SERVER?: string;
}

interface ImportMeta {
  readonly env: ImportMetaEnv;
}
