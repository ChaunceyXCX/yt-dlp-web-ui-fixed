/// <reference types="vite/client" />

// side effect style imports (stylesheets, fonts) must be declared for tsc:
// vite resolves them at build time, tsc needs an explicit declaration
declare module '*.css'
declare module '*.scss'
declare module '*.sass'
declare module '*.png'
declare module '*.svg'
declare module '*.webp'

// @fontsource ships plain css entry points without type declarations
declare module '@fontsource/*'
