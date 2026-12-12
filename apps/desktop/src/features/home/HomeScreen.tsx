const greeting = (h: number) => (h < 12 ? "Good morning" : h < 18 ? "Good afternoon" : "Good evening");

/** Placeholder; the real screen is built in a later ticket. */
export function HomeScreen() {
  return <h1>{greeting(new Date().getHours())}</h1>;
}
