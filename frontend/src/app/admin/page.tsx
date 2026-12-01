"use client";
// Admin opens on Users.
import { useEffect } from "react";
import { useRouter } from "@/lib/nav";

export default function AdminIndex() {
  const router = useRouter();
  useEffect(() => { router.replace("/admin/users"); }, [router]);
  return null;
}
