/** @type {import('tailwindcss').Config} */
export default {
  content: ['./index.html', './src/**/*.{vue,js}'],
  theme: {
    extend: {
      fontFamily: {
        display: ['Georgia', 'Cambria', 'serif'],
        sans: [
          'Inter',
          'ui-sans-serif',
          'system-ui',
          '-apple-system',
          'Segoe UI',
          'Roboto',
          'Helvetica Neue',
          'Arial',
          'sans-serif',
        ],
      },
      colors: {
        canvas: '#faf8f2',
        ink: '#25271e',
        line: '#e7e2d7',
        clay: '#9d452e',
        brand: {
          50: '#f2f4e9',
          100: '#e6ead6',
          200: '#cdd6b1',
          300: '#acba88',
          400: '#889d63',
          500: '#637a43',
          600: '#496031',
          700: '#384b27',
          800: '#2a381e',
          900: '#1f2a18',
        },
      },
    },
  },
  plugins: [],
}
