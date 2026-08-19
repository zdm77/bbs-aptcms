import fs from 'fs';
const lines = fs.readFileSync('src/sketch/pages/LoginPage.tsx', 'utf8').split('\n');
const indices = [133, 135, 136, 137, 165, 166, 243, 244, 290, 291, 293, 294];
indices.forEach(i => console.log(i + 1, JSON.stringify(lines[i])));