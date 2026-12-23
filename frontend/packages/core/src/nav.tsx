"use client";
import { createElement } from "react";
import { host, type LinkProps } from "./host";

/** A link of the system around, or a plain one. */
export default function Link(p: LinkProps) { return createElement(host().Link ?? "a", p); }

const plain = () => (href: string) => location.assign(href);
/** Opens a page of the system around. */
export const useGo = () => (host().useGo ?? plain)();
