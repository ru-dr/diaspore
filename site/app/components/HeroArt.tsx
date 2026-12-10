"use client";

import { useEffect, useState, type ReactNode } from "react";
import { SeedMosaic } from "./SeedMosaic";
import { closeSound, setSound as sfxSound } from "./sfx";

// The hero print: the living mosaic, wide and square, with the sound switch in its corner.
// On wide screens the headline sits on the print's open left side; on narrow ones it follows.
export function HeroArt({ children }: { children: ReactNode }) {
  const [sound, setSound] = useState(false);
  useEffect(() => closeSound, []);
  return (
    <div className="relative flex flex-1 flex-col">
      <figure className="flex min-h-0 flex-1 flex-col motion-safe:animate-rise">
        <div className="relative min-h-[460px] flex-1 overflow-hidden sm:min-h-[560px]">
          <SeedMosaic className="absolute inset-0" />
          <button
            type="button"
            aria-pressed={sound}
            onClick={() => {
              sfxSound(!sound);
              setSound(!sound);
            }}
            className={
              "absolute top-4 right-0 inline-flex h-10 cursor-pointer items-center gap-2 border border-ink/15 px-3.5 text-[14px] font-medium transition-colors duration-300 " +
              (sound
                ? "border-ink bg-ink text-paper"
                : "bg-paper/70 text-ink hover:bg-paper")
            }
          >
            <svg viewBox="0 0 16 16" width="15" height="15" aria-hidden="true">
              <path d="M2.5 6h2.5l3.5-3v10l-3.5-3H2.5z" fill="currentColor" />
              {sound ? (
                <path
                  d="M11 5.5a3.5 3.5 0 0 1 0 5M12.8 3.8a6 6 0 0 1 0 8.4"
                  fill="none"
                  stroke="currentColor"
                  strokeWidth="1.4"
                  strokeLinecap="square"
                />
              ) : (
                <path
                  d="M11 6l3.5 4M14.5 6 11 10"
                  fill="none"
                  stroke="currentColor"
                  strokeWidth="1.4"
                  strokeLinecap="square"
                />
              )}
            </svg>
            {sound ? "Sound on" : "Sound off"}
          </button>
        </div>
      </figure>
      {/* One copy of the headline: after the print on narrow screens, laid over its open left side on wide ones. */}
      <div className="flex flex-col gap-6 py-10 sm:py-14 lg:pointer-events-none lg:absolute lg:inset-x-0 lg:top-0 lg:bottom-0 lg:max-w-[min(46%,780px)] lg:justify-between lg:py-10 xl:py-12 [&_a]:pointer-events-auto">
        {children}
      </div>
    </div>
  );
}
