"use client";
import SendRequest from "@/components/site/SendRequest";
import { useParams } from "@/lib/nav";

export default function Service() {
  const { process } = useParams<{ process: string }>();
  return <SendRequest process={decodeURIComponent(process)} />;
}
