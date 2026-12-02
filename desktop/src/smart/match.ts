// Decides which category a photo belongs to, from embedding vectors alone (no
// model, no DOM), so it is unit-tested. Vectors are L2-normalised.
//
// Pictures and texts score on different scales (the same object in another
// photo is about 0.9, a fitting text about 0.65), so they are never compared
// with each other: matching one of the user's pictures wins first, then the
// texts compete among themselves.

/** Descriptions of the built-in categories. Names match smart.Defaults in Go. */
export const DEFAULTS: { name: string; texts: string[] }[] = [
  { name: '人物', texts: ['a photo of a person'] },
  { name: '動物', texts: ['a photo of a dog', 'a photo of a cat', 'a photo of a bird or another animal'] },
  { name: '食物', texts: ['a photo of food, a meal', 'a photo of a drink, coffee or tea', 'a photo of fruit or dessert'] },
  {
    name: '風景',
    texts: [
      'a nature landscape photo, mountain, beach, sea, sky, sunset',
      'a photo of plants, trees, flowers or a garden',
      'a photo of a city, street, building or architecture',
    ],
  },
  { name: '交通工具', texts: ['a photo of a vehicle, car, motorcycle, train or airplane'] },
  {
    name: '文件',
    texts: [
      'a photo or scan of a receipt or invoice with prices and a total',
      'a photo or scan of a paper document, contract, form or book page',
    ],
  },
  { name: '螢幕截圖', texts: ['a screenshot of a phone app, chat conversation or web page'] },
];

/** Competes like a category, but a photo it wins is not moved. */
export const OTHER = 'a photo of an object or something else';

/** Calibrated with toJPEG thumbnails; numbers in docs/SPEC-smart-classify.md. */
export const IMAGE_THRESHOLD = 0.84;
/** How far the best text must lead the runner-up category. */
export const TEXT_MARGIN = 0.01;

export type Vector = ArrayLike<number>;

export interface Candidate {
  name: string;
  images: Vector[];
  texts: Vector[];
}

export interface Decision {
  /** Category to move the photo to; '' leaves it in its date folder. */
  category: string;
  by: 'image' | 'text' | 'unsure';
}

export function dot(a: Vector, b: Vector): number {
  let sum = 0;
  for (let i = 0; i < a.length; i++) sum += a[i] * b[i];
  return sum;
}

const best = (photo: Vector, refs: Vector[]): number => refs.reduce((max, ref) => Math.max(max, dot(photo, ref)), -Infinity);

/** `labels` are the user's own, `defaults` the built-in ones, `other` the vector of OTHER. */
export function decide(photo: Vector, labels: Candidate[], defaults: Candidate[], other: Vector): Decision {
  let image = { name: '', score: -Infinity };
  for (const label of labels) {
    const score = best(photo, label.images);
    if (score > image.score) image = { name: label.name, score };
  }
  if (image.score >= IMAGE_THRESHOLD) return { category: image.name, by: 'image' };

  const ranked = [...labels, ...defaults]
    .filter((c) => c.texts.length > 0)
    .map((c) => ({ name: c.name, score: best(photo, c.texts) }));
  ranked.push({ name: '', score: dot(photo, other) });
  ranked.sort((a, b) => b.score - a.score);
  const [first, second] = ranked;
  if (first.name && (!second || first.score - second.score >= TEXT_MARGIN)) return { category: first.name, by: 'text' };
  return { category: '', by: 'unsure' };
}
