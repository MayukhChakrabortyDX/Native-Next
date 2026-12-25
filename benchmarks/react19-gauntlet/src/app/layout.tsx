export default function RootLayout({ children }: { children: any }) {
  return (
    <html lang="en">
      <head>
        <title>React 19 All-Hooks Gauntlet Benchmark</title>
      </head>
      <body>{children}</body>
    </html>
  );
}
