import { describe, expect, it } from 'vitest';
import { decide, type Candidate } from './match';

// Unit vectors in a plane: the angle between two sets their similarity.
const at = (cosine: number): number[] => [cosine, Math.sqrt(1 - cosine * cosine)];
const photo = [1, 0];
const label = (name: string, images: number[], texts: number[] = []): Candidate => ({
  name,
  images: images.map(at),
  texts: texts.map(at),
});

describe('decide', () => {
  const food = label('食物', [], [0.66]);
  const animal = label('動物', [], [0.6]);
  const other = at(0.6);

  it('picks the best default category when it leads clearly', () => {
    expect(decide(photo, [], [food, animal], other)).toEqual({ category: '食物', by: 'text' });
  });

  it('uses the best of several descriptions, not their average', () => {
    const mixed = label('風景', [], [0.2, 0.7]);
    expect(decide(photo, [], [food, mixed], other).category).toBe('風景');
  });

  it('leaves the photo alone when two categories are too close', () => {
    expect(decide(photo, [], [food, label('動物', [], [0.655])], other)).toEqual({ category: '', by: 'unsure' });
  });

  it('leaves the photo alone when "something else" wins', () => {
    expect(decide(photo, [], [food, animal], at(0.7)).category).toBe('');
  });

  it('lets a matching reference picture win over any text', () => {
    const bottle = label('我的水瓶', [0.4, 0.9]);
    expect(decide(photo, [bottle], [label('食物', [], [0.95])], other)).toEqual({ category: '我的水瓶', by: 'image' });
  });

  it('picks the closest of several matching labels', () => {
    expect(decide(photo, [label('A', [0.88]), label('B', [0.93])], [food], other).category).toBe('B');
  });

  it('ignores a reference picture below the threshold, however high next to texts', () => {
    expect(decide(photo, [label('我的水瓶', [0.8])], [food, animal], other).category).toBe('食物');
  });

  it('compares the texts of own labels with the defaults', () => {
    expect(decide(photo, [label('露營', [], [0.72])], [food, animal], other)).toEqual({ category: '露營', by: 'text' });
  });
});
