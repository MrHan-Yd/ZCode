export interface NativeBaselineCheckRequest {
  repositoryRoot: string;
}

export interface NativeBaselineRegistrySummary {
  id: string;
  source: string;
  items: number;
}

export interface NativeBaselineCheckResult {
  ok: boolean;
  registries: NativeBaselineRegistrySummary[];
  mappings: number;
  scenarios: number;
  errors: string[];
}

export interface NativeBaselineVerifier {
  check(request: NativeBaselineCheckRequest): Promise<NativeBaselineCheckResult>;
}
