"use client";

import { Check, Circle, Battery, Leaf } from "lucide-react";
import { clsx } from "clsx";
import type { Batch } from "@/lib/types";
import type { MarketRegion, PublicationAssessment } from "./types";
import { BatchLifecycleTracker } from "./BatchLifecycleTracker";

interface BatchStatusCardProps {
  batch: Batch;
  activationBlockerCount: number;
  passportCount: number;
  publicationAssessment: PublicationAssessment;
  region: MarketRegion;
}

interface Chip {
  id: string;
  label: string;
  done: boolean;
  icon: React.ReactNode;
}

export function BatchStatusCard({
  batch,
  activationBlockerCount,
  passportCount,
  publicationAssessment,
  region,
}: BatchStatusCardProps) {
  const s = batch.specs;
  const isEU = region === "EU";
  const isGlobal = region === "GLOBAL";

  const chips: Chip[] = [
    {
      id: "specs",
      label: "Specs recorded",
      done: !!(s.chemistry && s.capacity && batch.model_name),
      icon: <Battery className="h-3 w-3" />,
    },
  ];

  if (isEU || isGlobal) {
    chips.push({
      id: "carbon",
      label: "Carbon estimate recorded",
      done: !!(
        batch.carbon_footprint_result &&
        Object.keys(batch.carbon_footprint_result).length > 0
      ),
      icon: <Leaf className="h-3 w-3" />,
    });
  }

  return (
    <div className="bg-muted rounded-md p-4">
      <BatchLifecycleTracker
        embedded
        status={batch.status}
        activationBlockerCount={activationBlockerCount}
        publicationAssessment={publicationAssessment}
        passportCount={passportCount}
      />

      <div className="mt-3 border-t border-border pt-3">
        <span className="text-[10px] font-mono uppercase tracking-widest text-muted-foreground">
          Batch data
        </span>
        <div className="mt-2 flex flex-wrap gap-2">
          {chips.map((chip) => (
            <div
              key={chip.id}
              className={clsx(
                "inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full text-[10px] font-medium uppercase tracking-wider transition-colors",
                chip.done
                  ? "bg-emerald-500/10 text-emerald-500"
                  : "bg-background text-muted-foreground",
              )}
              title={chip.label}
            >
              {chip.done ? <Check className="h-3 w-3" /> : <Circle className="h-3 w-3" />}
              {chip.label}
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}
