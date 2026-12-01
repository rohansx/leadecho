// market talk: news stories people keep retelling, and competitors promoting
// themselves. Posts the noise filter labelled; none of them are leads.
import { request } from "./api";

export interface MarketPost {
  mention_id: string;
  platform: string;
  author: string;
  text: string;
  url: string;
  at: string;
}

export interface MarketGroup {
  name: string;
  count: number;
  platforms?: string[];
  first_at: string;
  last_at: string;
  posts: MarketPost[];
}

export interface MarketResponse {
  window_days: number;
  stories: MarketGroup[];
  competitors: MarketGroup[];
}

export const MARKET_KEY = ["market"] as const;

export const getMarket = () => request<MarketResponse>("/market");
