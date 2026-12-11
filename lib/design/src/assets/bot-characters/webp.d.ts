/**
 * What importing a WebP gives: Vite answers with the URL, Next with an
 * object that holds it.
 */
declare module "*.webp" {
  const image: string | { src: string };
  export default image;
}
