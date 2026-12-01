/**
 * Builds a CSV file that Excel opens as UTF-8 with columns split by semicolons, the Russian
 * default. A cell that starts like a formula is prefixed with an apostrophe: supplier names and
 * notes come from web pages and from people, and a spreadsheet must not run them.
 */
export function toCSV(rows: readonly (readonly string[])[]): string {
  return '﻿' + rows.map((row) => row.map(cell).join(';')).join('\r\n') + '\r\n';
}

function cell(value: string): string {
  let v = value;
  if (/^[=+\-@\t\r]/.test(v)) v = "'" + v;
  return /[";\r\n]/.test(v) ? `"${v.replaceAll('"', '""')}"` : v;
}

/** Offers the text to the browser as a file download. */
export function download(filename: string, content: string): void {
  const url = URL.createObjectURL(new Blob([content], { type: 'text/csv;charset=utf-8' }));
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  a.click();
  URL.revokeObjectURL(url);
}
