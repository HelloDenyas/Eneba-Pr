const euro = new Intl.NumberFormat('en-IE', { style: 'currency', currency: 'EUR' })

export function formatPrice(cents: number) {
  return euro.format(cents / 100)
}

const platformNames: Record<string, string> = {
  'epic-games': 'Epic Games',
  gog: 'GOG',
  'nintendo-switch': 'Nintendo Switch',
  playstation: 'PlayStation',
  'playstation-4': 'PlayStation 4',
  'playstation-5': 'PlayStation 5',
  pc: 'PC',
  steam: 'Steam',
  xbox: 'Xbox',
  'xbox-one': 'Xbox One',
  'xbox-series': 'Xbox Series X|S',
}

const regionNames: Record<string, string> = {
  GLOBAL: 'Global',
  EU: 'Europe',
  LATAM: 'Latin America',
  NA: 'North America',
  UK: 'United Kingdom',
}

export function platformLabel(platform: string) {
  return platformNames[platform] ?? platform
}

export function regionLabel(region: string) {
  return regionNames[region] ?? region
}
