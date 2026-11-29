import { describe, expect, it } from 'vitest';
import { getChannelVisibleModels } from './channel-model-alias';

describe('channel visible models', () => {
  it('preserves historical plain identifiers exactly', () => {
    expect(
      getChannelVisibleModels(' legacy-model ,vendor/model:latest'),
    ).toEqual([' legacy-model ', 'vendor/model:latest']);
  });
  it('uses aliases for testing, deduplicates, and preserves plain models', () => {
    expect(
      getChannelVisibleModels(' gpt-4o | a ,gpt-4o|b,plain,gpt-4o|a'),
    ).toEqual(['a', 'b', 'plain']);
    expect(getChannelVisibleModels('')).toEqual([]);
    expect(getChannelVisibleModels(['gpt|a', 'plain'])).toEqual(['a', 'plain']);
  });
});
