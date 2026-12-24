const shades = { DEFAULT: "#7c3aed", dark: "#4c1d95" } as const;

export const radii: { lg: string; md: string } = {
  lg: "var(--radius)",
  md: "calc(var(--radius) - 2px)",
};

export default shades;
