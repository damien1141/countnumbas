// The currency list, in one place so Settings and the expense editor cannot
// disagree about which codes exist.
//
// Codes must be ones Frankfurter publishes, because that is what conversion
// looks up. A code that is missing here simply cannot be selected.

export const CURRENCIES = [
  { code: 'USD', symbol: '$', label: 'US dollar' },
  { code: 'EUR', symbol: '€', label: 'Euro' },
  { code: 'GBP', symbol: '£', label: 'Pound sterling' },
  { code: 'CAD', symbol: 'CA$', label: 'Canadian dollar' },
  { code: 'AUD', symbol: 'A$', label: 'Australian dollar' },
  { code: 'INR', symbol: '₹', label: 'Indian rupee' },
  { code: 'JPY', symbol: '¥', label: 'Japanese yen' },
  { code: 'BRL', symbol: 'R$', label: 'Brazilian real' },
  { code: 'ZAR', symbol: 'R', label: 'South African rand' },
  { code: 'SEK', symbol: 'kr', label: 'Swedish krona' },
  { code: 'CHF', symbol: 'CHF ', label: 'Swiss franc' },
];

// OTHER_CURRENCIES is every code, for pickers that exclude the home one at
// render time.
export const OTHER_CURRENCIES = CURRENCIES.map(c => c.code);

export function symbolFor(code: string): string {
  return CURRENCIES.find(c => c.code === code)?.symbol ?? code;
}
