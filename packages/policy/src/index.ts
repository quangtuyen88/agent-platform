export interface ClassGuidance {
  allow: boolean;
  reason: string;
  guidance: string;
}

/** Phase 1 code lock. Confidential stays denied even if a catalog row is flipped. */
export function phase1Allows(infoClass: string | undefined): boolean {
  return (infoClass ?? "").trim().toLowerCase() === "internal";
}

export function classGuidance(infoClass: string | undefined): string {
  if ((infoClass ?? "").trim().toLowerCase() === "confidential") {
    return "Class confidential is defined and disabled. Phase 1 fails closed and will not start a session.";
  }
  return "Only the internal information class is enabled.";
}

export function decideClass(infoClass: string | undefined): ClassGuidance {
  if (!phase1Allows(infoClass)) {
    return { allow: false, reason: "class_not_enabled_in_phase1", guidance: classGuidance(infoClass) };
  }
  return { allow: true, reason: "class_enabled", guidance: "" };
}
