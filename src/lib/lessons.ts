import type { LessonSummary } from "./engine";

/**
 * The number shown beside each lesson, in order. Optional lessons don't get
 * one, so adding a challenge doesn't renumber the lessons after it.
 */
export function lessonNumbers(lessons: LessonSummary[]): (number | undefined)[] {
  let n = 0;
  return lessons.map((l) => (l.optional ? undefined : ++n));
}

/** "12. Title", or "Title (optional)". */
export const lessonLabel = (l: LessonSummary, number: number | undefined) => (number ? `${number}. ${l.title}` : `${l.title} (optional)`);

export interface CourseProgress {
  done: number;
  total: number;
  /** Optional lessons, which don't count toward finishing the course. */
  optionalDone: number;
  optionalTotal: number;
}

export function courseProgress(lessons: LessonSummary[], isDone: (lessonId: string) => boolean): CourseProgress {
  const required = lessons.filter((l) => !l.optional);
  const optional = lessons.filter((l) => l.optional);
  // A course of nothing but optional lessons still needs something to count.
  const counted = required.length ? required : optional;
  const extra = required.length ? optional : [];
  return {
    done: counted.filter((l) => isDone(l.id)).length,
    total: counted.length,
    optionalDone: extra.filter((l) => isDone(l.id)).length,
    optionalTotal: extra.length,
  };
}

/** Explains the count in a tooltip when a course has optional lessons. */
export const optionalNote = (p: CourseProgress) =>
  p.optionalTotal ? `Plus ${p.optionalDone} of ${p.optionalTotal} optional lesson${p.optionalTotal === 1 ? "" : "s"}, which don't count toward finishing the course` : undefined;
