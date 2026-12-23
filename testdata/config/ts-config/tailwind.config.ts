import type { Config } from "tailwindcss";
import { type PluginAPI } from "tailwindcss/types/config";
import { fontFamily } from "tailwindcss/defaultTheme";
import colors from "tailwindcss/colors";
import brand, { radii as cornerRadii } from "./theme/brand";
import * as extra from "./theme/extra.js";
import spacing from "./theme/spacing.json";

type Shade = Record<string, Array<Record<number, string>>>;
interface Options<T = string> { name: T; nested?: { deep: () => void } }
declare const unused: Shade;

const enabled = <T,>(value: T, on: boolean = true): T | undefined => (on ? value : undefined);
const base = { sans: ["var(--font-sans)", ...fontFamily.sans] } as const;

const config: Config = {
  darkMode: ["class", '[data-theme="dark"]'],
  content: ["./pages/**/*.{ts,tsx}", "./components/**/*.{ts,tsx}"],
  theme: {
    extend: {
      fontFamily: { sans: [...base.sans] },
      colors: {
        brand: brand as Record<string, string>,
        info: colors.sky[500],
        ...extra.palette,
        maybe: enabled<string>("#123456")!,
      },
      borderRadius: { ...cornerRadii, xl: `calc(${cornerRadii.lg} + 4px)` },
      spacing: { ...spacing, [`${1 + 1}xs`]: "0.125rem" },
    },
  },
  plugins: [
    function ({ addUtilities }: PluginAPI): void {
      addUtilities({ ".content-auto": { "content-visibility": "auto" } });
    },
  ],
} satisfies Config;

export default config;
