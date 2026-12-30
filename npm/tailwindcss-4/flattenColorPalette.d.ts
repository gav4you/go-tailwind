type Colors = { [key: string | number]: string | Colors }

export default function flattenColorPalette(colors: Colors): Record<string, string>
