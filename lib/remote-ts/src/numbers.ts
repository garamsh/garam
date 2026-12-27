// The numbers of one sender's envelopes (spec 9.3 and 9.4).
import { refuse, type Reason } from "./refusal";

/** How far two clocks may be apart, in milliseconds. */
export const CLOCK_TOLERANCE = 5 * 60 * 1000;

/**
 * Whether an end is so far behind the clock now that an envelope with
 * it is refused.
 */
export function past(until: number, now: number): boolean {
  return until < now - CLOCK_TOLERANCE;
}

/** The numbers of one sender that only rise. */
export type Marks = {
  /**
   * The highest kept number up to which every one is used or has ended.
   * This device's own words carry it as `received`.
   */
  through: number;
  /** The highest kept number there is known to be. */
  known: number;
  /** The highest number taken of the class `live`. */
  live: number;
  /** The highest number taken of the class `latest`. */
  latest: number;
  /** Up to which the other device has this one's kept words. */
  received: number;
};

/** One kept number that was used or has ended. */
export type Row = {
  number: number;
  /** The word's ID, left out where none could be read. */
  id?: string;
  /** When the envelope ends. */
  until: number;
  /** The number ended and no word came. */
  ended?: boolean;
};

/**
 * All that an envelope changes of the numbers of its sender. It is
 * stored in one transaction with what the word did and the receipt, and
 * only then applied.
 */
export type Change = {
  marks: Marks;
  /** Rows to write, over those with the same number. */
  put: Row[];
  /** Numbers whose rows, with their receipts, are deleted. */
  forget: number[];
};

const zero: Marks = {
  through: 0,
  known: 0,
  live: 0,
  latest: 0,
  received: 0,
};

/**
 * What a device keeps of one sender: the marks, and a row for each kept
 * number that was used. Both are stored, and each change says which of
 * them to write.
 */
export class Numbers {
  private readonly rows: Map<number, Row>;

  constructor(
    public marks: Marks = zero,
    rows: Row[] = [],
  ) {
    this.rows = new Map(rows.map((row) => [row.number, row]));
  }

  /** Makes this what was stored with `change`. */
  apply(change: Change): void {
    this.marks = change.marks;
    for (const row of change.put) this.rows.set(row.number, row);
    for (const number of change.forget) this.rows.delete(number);
  }

  /** The numbers to ask for again, at most `limit` of them. */
  missing(limit: number): number[] {
    const missing: number[] = [];
    let n = this.marks.through + 1;
    for (; n <= this.marks.known && missing.length < limit; n++) {
      if (!this.rows.has(n)) missing.push(n);
    }
    return missing;
  }

  /** A change that changes nothing yet. */
  change(): Change {
    return { marks: { ...this.marks }, put: [], forget: [] };
  }

  /**
   * Notes in `change` an opened kept word of a number. It answers
   * `again` where the word was taken before and `id_used` where the ID
   * stands under another number, which is used all the same. With any
   * other refusal it throws and nothing changes.
   */
  take(
    change: Change,
    number: number,
    until: number,
    id?: string,
  ): Reason | undefined {
    const row = this.rows.get(number);
    if (row ? row.ended : number <= this.marks.through) refuse("ended");
    if (row) {
      if (row.id !== id) refuse("number_used");
      if (until > row.until) change.put.push({ ...row, until });
      return "again";
    }
    change.put.push({ number, until, ...(id !== undefined && { id }) });
    if (id === undefined) return undefined;
    for (const other of this.rows.values()) {
      if (other.id === id) return "id_used";
    }
    return undefined;
  }

  /** Notes in `change` that a number ended, unless it was used. */
  end(change: Change, number: number, until: number): void {
    if (!this.rows.has(number) && number > this.marks.through) {
      change.put.push({ number, until, ended: true });
    }
  }

  /**
   * Moves the marks of `change` on, by its rows and by the oldest
   * number the sender still keeps, and forgets each row that no
   * envelope can ask for any longer.
   */
  settle(change: Change, oldest: number, now: number): void {
    const rows = new Map(this.rows);
    const marks = change.marks;
    for (const row of change.put) {
      rows.set(row.number, row);
      marks.known = Math.max(marks.known, row.number);
    }
    marks.through = Math.max(marks.through, oldest - 1);
    while (rows.has(marks.through + 1)) marks.through++;
    marks.known = Math.max(marks.known, marks.through);
    const over = (row: Row) =>
      row.number <= marks.through &&
      (row.ended === true || past(row.until, now));
    change.put = change.put.filter((row) => !over(row));
    for (const [number] of this.rows) {
      const row = rows.get(number);
      if (row && over(row)) change.forget.push(number);
    }
    change.forget.sort((a, b) => a - b);
  }
}
