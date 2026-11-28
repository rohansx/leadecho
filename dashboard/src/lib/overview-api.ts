// overview: API client.
import { request } from "./api";
import type { Overview } from "./overview";

export const OVERVIEW_KEY = ["overview"];

export const getOverview = (): Promise<Overview> => request<Overview>("/overview");
