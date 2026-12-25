export enum Shade { Soft, Hard = Soft + 4 }

export const palette: Readonly<Record<Shade, `#${string}`>> = {
  [Shade.Soft]: '#f1f5f9',
  [Shade.Hard]: '#0f172a',
} as const
