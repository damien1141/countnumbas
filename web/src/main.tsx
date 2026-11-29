import { render } from 'preact';
import App from './App';
import './styles.css';

// index.html's boot snippet already set data-theme pre-paint; initTheme runs
// inside App's first state initialiser so there is one owner of the choice.
render(<App />, document.getElementById('app')!);
