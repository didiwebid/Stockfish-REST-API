// Stockfish API Documentation Scripts

// Copy to clipboard functionality
document.addEventListener('DOMContentLoaded', function() {
    // Initialize copy buttons
    initializeCopyButtons();
    
    // Initialize API test form
    initializeAPITestForm();
    
    // Initialize preset positions
    initializePresetButtons();
});

// Copy to clipboard functionality
function initializeCopyButtons() {
    const copyButtons = document.querySelectorAll('.copy-btn');
    
    copyButtons.forEach(button => {
        button.addEventListener('click', function() {
            const textToCopy = this.getAttribute('data-copy');
            
            if (textToCopy) {
                copyToClipboard(textToCopy, this);
            }
        });
    });
}

// Advanced copy handling for complex code blocks
function copyToClipboard(text, button) {
    if (navigator.clipboard && window.navigator.clipboard.writeText) {
        // Modern browser with clipboard API
        navigator.clipboard.writeText(text).then(function() {
            showCopyFeedback(button, 'Copied!');
        }).catch(function(err) {
            // Fallback for clipboard API failure
            fallbackCopyTextToClipboard(text, button);
        });
    } else {
        // Fallback for older browsers
        fallbackCopyTextToClipboard(text, button);
    }
}

// Fallback copy method
function fallbackCopyTextToClipboard(text, button) {
    const textArea = document.createElement("textarea");
    textArea.value = text;
    
    // Avoid scrolling to bottom
    textArea.style.top = "0";
    textArea.style.left = "0";
    textArea.style.position = "fixed";
    textArea.style.opacity = "0";
    
    document.body.appendChild(textArea);
    textArea.focus();
    textArea.select();
    
    try {
        const successful = document.execCommand('copy');
        if (successful) {
            showCopyFeedback(button, 'Copied!');
        } else {
            showCopyFeedback(button, 'Failed to copy');
        }
    } catch (err) {
        console.error('Fallback copy failed', err);
        showCopyFeedback(button, 'Failed to copy');
    }
    
    document.body.removeChild(textArea);
}

// Show feedback when copying
function showCopyFeedback(button, message) {
    const originalIcon = button.innerHTML;
    
    // Change to checkmark icon
    button.innerHTML = `
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <polyline points="20 6 9 17 4 12"></polyline>
        </svg>
        <span>${message}</span>
    `;
    
    // Revert after 2 seconds
    setTimeout(() => {
        button.innerHTML = originalIcon;
    }, 2000);
}

// API Test Form Initialization
function initializeAPITestForm() {
    const analyzeBtn = document.getElementById('analyze-btn');
    const loadingIndicator = document.getElementById('loading-indicator');
    const resultSection = document.getElementById('result-section');
    const errorMsg = document.getElementById('error-message');
    
    if (!analyzeBtn) return;
    
    analyzeBtn.addEventListener('click', async function() {
        // Get form values
        const fenInput = document.getElementById('fen-input');
        const depthInput = document.getElementById('depth-input');
        const timeInput = document.getElementById('time-input');
        const multipvInput = document.getElementById('multipv-input');
        
        const fen = fenInput.value.trim();
        const depth = parseInt(depthInput.value) || 15;
        const time = parseInt(timeInput.value) || 1000;
        const multipv = parseInt(multipvInput.value) || 1;
        
        // Validate FEN
        if (!fen) {
            showError('Please enter a FEN position');
            return;
        }
        
        // Show loading, hide previous results
        loadingIndicator.style.display = 'flex';
        resultSection.style.display = 'none';
        errorMsg.style.display = 'none';
        
        // Make API request
        try {
            const result = await analyzePosition(fen, { depth, multipv, time });
            displayResult(result);
        } catch (error) {
            showError(error.message);
        } finally {
            loadingIndicator.style.display = 'none';
        }
    });
    
    // Copy result button
    const copyBtn = document.getElementById('copy-result');
    if (copyBtn) {
        copyBtn.addEventListener('click', function() {
            const resultSection = document.getElementById('result-section');
            const bestMove = document.getElementById('result-best-move').textContent;
            const ponder = document.getElementById('result-ponder').textContent;
            
            const copyText = `Best Move: ${bestMove}\nPonder: ${ponder}`;
            copyToClipboard(copyText, this);
        });
    }
}

// Analyze position via API
async function analyzePosition(fen, options = {}) {
    const url = 'https://stockfish-api.didi.web.id/api/v1/analyze';
    
    const payload = {
        fen: fen,
        depth: options.depth || 15,
        multipv: options.multipv || 1,
        time: options.time || 1000
    };
    
    const response = await fetch(url, {
        method: 'POST',
        headers: {
            'Content-Type': 'application/json'
        },
        body: JSON.stringify(payload)
    });
    
    if (!response.ok) {
        let errorMessage = `HTTP error! Status: ${response.status}`;
        try {
            const errorData = await response.json();
            errorMessage = errorData.message || errorMessage;
        } catch (e) {
            // Keep default error message
        }
        throw new Error(errorMessage);
    }
    
    return await response.json();
}

// Display analysis result - Fixed for actual API response format
function displayResult(data) {
    // Hide error
    const errorMsg = document.getElementById('error-message');
    if (errorMsg) errorMsg.style.display = 'none';
    
    // Show result section
    const resultSection = document.getElementById('result-section');
    if (resultSection) resultSection.style.display = 'block';
    
    // Update best move
    const bestMoveEl = document.getElementById('result-best-move');
    if (bestMoveEl) bestMoveEl.textContent = data.best_move || 'N/A';
    updateBoardAfterAnalysis(data.best_move);
    
    // Update ponder
    const ponderEl = document.getElementById('result-ponder');
    if (ponderEl) ponderEl.textContent = data.ponder || 'N/A';
    
    // Update count
    const countEl = document.getElementById('result-count');
    if (countEl) countEl.textContent = `${data.evaluations?.length || 0} evaluations`;
    
    // Build evaluation table
    const tbody = document.getElementById('evaluation-tbody');
    if (tbody && data.evaluations) {
        tbody.innerHTML = data.evaluations.map(eval => {
            let scoreText = '';
            // API returns score_cp and score_mate at eval level, not nested
            if (eval.score_cp !== undefined) {
                scoreText = `${eval.score_cp} cp`;
            } else if (eval.score_mate !== undefined) {
                scoreText = `Mate in ${eval.score_mate}`;
            }
            
            // Extract principal variation (best line)
            const pv = eval.pv || '-';
            
            // Generate explanation based on score
            let explanation = '';
            if (eval.score_cp !== undefined) {
                const absScore = Math.abs(eval.score_cp);
                if (absScore < 20) {
                    explanation = 'Equal position';
                } else if (absScore < 100) {
                    const pawnAdvantage = (absScore / 100).toFixed(1);
                    explanation = eval.score_cp > 0 ? 
                        `White advantage (~${pawnAdvantage} pawns)` : 
                        `Black advantage (~${pawnAdvantage} pawns)`;
                } else if (absScore < 300) {
                    explanation = eval.score_cp > 0 ? 
                        'Moderate advantage for White' : 
                        'Moderate advantage for Black';
                } else if (absScore < 600) {
                    explanation = eval.score_cp > 0 ? 
                        'Large advantage for White' : 
                        'Large advantage for Black';
                } else {
                    explanation = eval.score_cp > 0 ? 
                        'Winning position for White' : 
                        'Winning position for Black';
                }
            } else if (eval.score_mate !== undefined) {
                explanation = `Mate in ${Math.abs(eval.score_mate)} moves`;
            } else {
                explanation = 'Evaluation unavailable';
            }

            return `
                <tr>
                    <td>${eval.depth}</td>
                    <td>${scoreText}</td>
                    <td><code>${pv}</code></td>
                    <td>${explanation}</td>
                </tr>
            `;
        }).join('');
    }
}

// Show error message
function showError(message) {
    const errorMsg = document.getElementById('error-message');
    if (errorMsg) {
        errorMsg.textContent = message;
        errorMsg.style.display = 'block';
    }
}

// Initialize preset position buttons
function initializePresetButtons() {
    const presetButtons = document.querySelectorAll('.preset-position');
    
    presetButtons.forEach(btn => {
        btn.addEventListener('click', function() {
            const fen = this.getAttribute('data-fen');
            const fenInput = document.getElementById('fen-input');
            
            if (fenInput) {
                fenInput.value = fen;
                
                // Auto-analyze
                const analyzeBtn = document.getElementById('analyze-btn');
                if (analyzeBtn) {
                    analyzeBtn.click();
                }
            }
        });
    });
    
    // Initialize preset buttons from examples page and api-test form
    document.querySelectorAll('.preset-btn').forEach(btn => {
        btn.addEventListener('click', function() {
            // First check for data-fen attribute (new format)
            const fen = this.getAttribute('data-fen');
            
            if (fen) {
                const fenInput = document.getElementById('fen-input');
                if (fenInput) {
                    fenInput.value = fen;
                    
                    // Auto-analyze
                    const analyzeBtn = document.getElementById('analyze-btn');
                    if (analyzeBtn) {
                        analyzeBtn.click();
                    }
                }
                return;
            }
            
            // Fallback for id-based buttons
            const presetName = this.id.replace('load-', '').replace('-', ' ');
            
            let fenValue = '';
            switch(presetName) {
                case 'start position':
                    fenValue = 'rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1';
                    break;
                case 'fool mate':
                    fenValue = 'rnb1kbnr/pppp1ppp/8/4p3/6Pq/5P2/PPPPP2P/RNBQKBNR w KQk - 1 3';
                    break;
                case 'king pawn':
                    fenValue = 'rnbqkbnr/pppp1ppp/8/4p3/4P3/8/PPPP1PPP/RNBQKBNR w KQkq - 0 2';
                    break;
                default:
                    fenValue = 'rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1';
            }

            const fenInput = document.getElementById('fen-input');
            if (fenInput) fenInput.value = fenValue;
        });
    });
}

// Health check function
async function healthCheck() {
    try {
        const response = await fetch('https://stockfish-api.didi.web.id/health');
        return response.ok;
    } catch (error) {
        console.error('Health check failed:', error);
        return false;
    }
}

// Initialize preset button handlers for api-test.html (deprecated - kept for compatibility)
function initializePresetButtonsForTestPage() {
    // Now handled by the unified handler above
}

// Add keyboard navigation support
document.addEventListener('keydown', function(e) {
    // Ctrl/Cmd + K to focus search
    if ((e.ctrlKey || e.metaKey) && e.key === 'k') {
        const searchInput = document.querySelector('[role="search"] input');
        if (searchInput) {
            e.preventDefault();
            searchInput.focus();
        }
    }
});

// Smooth scroll for anchor links
document.querySelectorAll('a[href^="#"]').forEach(anchor => {
    anchor.addEventListener('click', function (e) {
        const target = document.querySelector(this.getAttribute('href'));
        if (target) {
            e.preventDefault();
            target.scrollIntoView({
                behavior: 'smooth',
                block: 'start'
            });
        }
    });
});

// Lazy loading for images (if any)
document.querySelectorAll('img[loading="lazy"]').forEach(img => {
    img.src = img.dataset.src;
});

// Animation on scroll (fade in)
const observerOptions = {
    threshold: 0.1,
    rootMargin: '0px 0px -50px 0px'
};

const observer = new IntersectionObserver(function(entries) {
    entries.forEach(entry => {
        if (entry.isIntersecting) {
            entry.target.style.opacity = '1';
            entry.target.style.transform = 'translateY(0)';
        }
    });
}, observerOptions);

document.querySelectorAll('.card, .endpoint-card, .example-card').forEach(card => {
    card.style.opacity = '0';
    card.style.transform = 'translateY(30px)';
    card.style.transition = 'opacity 0.6s ease, transform 0.6s ease';
    observer.observe(card);
});

// Form validation
function validateForm(form) {
    const required = form.querySelectorAll('[required]');
    let isValid = true;
    
    required.forEach(field => {
        if (!field.value.trim()) {
            isValid = false;
            field.classList.add('error');
        } else {
            field.classList.remove('error');
        }
    });
    
    return isValid;
}

// Initialize on DOM ready
if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', function() {
        initializePresetButtonsForTestPage();
    });
}
// Chessboard Initialization & Highlighting Logic
window.addEventListener('load', function() {
    if (!document.getElementById('board')) return;

    if (typeof Chessboard === 'undefined') {
        console.error('Chessboard.js library is not loaded.');
        return;
    }

    window.board = Chessboard('board', {
        position: 'start',
        draggable: false,
        pieceTheme: 'img/chesspieces/wikipedia/{piece}.png'
    });

    const fenInput = document.getElementById('fen-input');
    if (fenInput) {
        fenInput.addEventListener('input', function() {
            try { window.board.position(this.value); } catch(e) { console.error("Invalid FEN:", e); }
        });
    }

    document.querySelectorAll('.preset-btn, .preset-position').forEach(btn => {
        btn.addEventListener('click', function() {
            const fen = this.getAttribute('data-fen');
            if (fen && window.board) {
                window.board.position(fen);
                if (fenInput) fenInput.value = fen;
                // Clear highlights on preset change
                document.querySelectorAll('.highlight-square').forEach(el => el.classList.remove('highlight-square'));
            }
        });
    });
});

function highlightBestMoveSquares(bestMove) {
    if (!bestMove || bestMove.length < 4) return;

    const fromSquare = bestMove.slice(0, 2);
    const toSquare = bestMove.slice(2, 4);

    document.querySelectorAll("#board div").forEach(el => {
        if (el.className && el.className.indexOf("square-") !== -1) {
            el.style.backgroundColor = "";
            el.style.boxShadow = "";
        }
    });

    const highlightSq = (sq) => {
        const el = document.querySelector("#board .square-" + sq) || document.querySelector(".square-" + sq);
        if (el) {
            el.style.backgroundColor = "rgba(0, 177, 106, 0.4)";
            el.style.boxShadow = "inset 0 0 3px 3px #00b16a";
        }
    };

    highlightSq(fromSquare);
    highlightSq(toSquare);
}

function updateBoardAfterAnalysis(bestMove) {
    if (window.board && bestMove && bestMove.length >= 4) {
        window.board.move(bestMove.slice(0, 2) + "-" + bestMove.slice(2, 4));
        highlightBestMoveSquares(bestMove);
    }
}
