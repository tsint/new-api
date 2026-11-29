// Administrative channel configuration keeps upstream|alias expressions intact.
// Calls and channel tests use the public name on the right of the separator.
export function getChannelVisibleModels(models) {
  const entries = Array.isArray(models) ? models : (models || '').split(',');
  return [
    ...new Set(
      entries
        .map((entry) => {
          const separator = entry.indexOf('|');
          return separator < 0 ? entry : entry.slice(separator + 1).trim();
        })
        .filter(Boolean),
    ),
  ];
}
